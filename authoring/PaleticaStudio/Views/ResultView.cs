using System.Windows;
using System.Windows.Input;
using System.Windows.Media;
using System.Windows.Media.Imaging;
using PaleticaStudio.Core;
namespace PaleticaStudio.Views;

public sealed class PixelPickedEventArgs(int pixel) : EventArgs { public int Pixel { get; }=pixel; }
public sealed class ResultView : FrameworkElement
{
    public event EventHandler<PixelPickedEventArgs>? PixelPicked;
    public Draft? Draft { get; private set; }
    public BitmapSource? Original { get; private set; }
    public string Mode { get; set; }="result";
    public bool Contours { get; set; }
    public bool Directions { get; set; }
    public bool BrushBoundaries { get; set; }
    public int SelectedColour { get; private set; }=-1;
    public int SelectedPixelCount { get; private set; }
    BitmapSource? selection;
    Geometry? selectedGeometry;
    List<(int Colour,Geometry Geometry)> groups=[];
    double zoom=1,split=.5;Vector pan;Point last;bool panning,comparing;
    public ResultView(){ClipToBounds=true;Focusable=true;}
    public void SetContent(Draft? draft,BitmapSource? original)
    {
        Draft=draft;Original=original;groups=draft==null?[]:PreviewGeometry.Groups(draft);ClearSelection();
    }
    public void ClearSelection(){selection=null;selectedGeometry=null;SelectedColour=-1;SelectedPixelCount=0;InvalidateVisual();}
    public void SelectColour(int colour)
    {
        ClearSelection();if(Draft==null||colour<0||colour>=Draft.Palette.Count)return;
        SelectedColour=colour;SelectedPixelCount=Draft.Palette[colour].PixelCount;
        selectedGeometry=Draft.ColourOutlines.Count==Draft.Palette.Count?Draft.ColourOutlines[colour]:groups[colour].Geometry;
        InvalidateVisual();
    }
    public void Fit(){zoom=1;pan=new();InvalidateVisual();}
    Rect Frame(){double side=Math.Max(1,Math.Min(ActualWidth-12,ActualHeight-12))*zoom;return new((ActualWidth-side)/2+pan.X,(ActualHeight-side)/2+pan.Y,side,side);}
    public void SelectPixels(int[]? pixels)
    {
        ClearSelection();if(Draft==null||pixels?.Length is not >0)return;
        int n=Draft.Side;SelectedPixelCount=pixels.Length;var data=new byte[n*n*4];var mask=new bool[n*n];foreach(int p in pixels)mask[p]=true;
        void Paint(int p,byte b,byte g,byte r,byte a){data[p*4]=b;data[p*4+1]=g;data[p*4+2]=r;data[p*4+3]=a;}
        foreach(int p in pixels)Paint(p,35,209,255,65);
        int thickness=Math.Max(1,(int)Math.Ceiling(n/700.0));
        foreach(int p in pixels)
        {
            int x=p%n,y=p/n;
            if(x>0&&x<n-1&&y>0&&y<n-1&&mask[p-1]&&mask[p+1]&&mask[p-n]&&mask[p+n])continue;
            for(int dy=-thickness;dy<=thickness;dy++)for(int dx=-thickness;dx<=thickness;dx++)
            {
                int xx=x+dx,yy=y+dy;if(xx<0||xx>=n||yy<0||yy>=n)continue;int q=yy*n+xx;
                if(mask[q])Paint(q,35,209,255,245);else Paint(q,37,52,46,225);
            }
        }
        var bitmap=BitmapSource.Create(n,n,96,96,PixelFormats.Bgra32,null,data,n*4);bitmap.Freeze();selection=bitmap;InvalidateVisual();
    }
    protected override void OnRender(DrawingContext dc)
    {
        base.OnRender(dc);if(Draft==null)return;var frame=Frame();dc.DrawRectangle(System.Windows.Media.Brushes.White,null,frame);dc.PushClip(new RectangleGeometry(frame));
        if(Mode=="original"&&Original!=null)dc.DrawImage(Original,frame);
        else
        {
            dc.PushTransform(new TranslateTransform(frame.X,frame.Y));dc.PushTransform(new ScaleTransform(frame.Width/1000,frame.Height/1000));
            var brushes=Draft.Palette.Select(s=>(SolidColorBrush)new BrushConverter().ConvertFromString(s.Hex)!).ToArray();
            foreach(var group in groups)dc.DrawGeometry(brushes[group.Colour],null,group.Geometry);
            if(Contours)
            {
                var pen=new Pen(new SolidColorBrush(Color.FromArgb(175,25,45,38)),.85);
                foreach(var outline in Draft.ColourOutlines)dc.DrawGeometry(null,pen,outline);
            }
            if(BrushBoundaries)foreach(var region in Draft.Regions)dc.DrawGeometry(null,new Pen(new SolidColorBrush(Color.FromArgb(95,25,45,38)),.6),region.Geometry);
            if(Directions)foreach(var region in Draft.Regions)
            {
                var p=region.Label is {Length:2} l?new Point(l[0],l[1]):new Point(region.PreviewAnchor.X,region.PreviewAnchor.Y);
                double angle=region.Angle*Math.PI/180,len=Math.Clamp(region.Width*1.5,8,44);var v=new Vector(Math.Cos(angle)*len,Math.Sin(angle)*len);
                dc.DrawLine(new Pen(System.Windows.Media.Brushes.DarkSlateGray,4),p-v/2,p+v/2);dc.DrawLine(new Pen(System.Windows.Media.Brushes.White,1.5),p-v/2,p+v/2);
                var end=p+v/2;var a=new Vector(Math.Cos(angle+.65)*6,Math.Sin(angle+.65)*6);var b=new Vector(Math.Cos(angle-.65)*6,Math.Sin(angle-.65)*6);
                dc.DrawLine(new Pen(System.Windows.Media.Brushes.White,1.5),end,end-a);dc.DrawLine(new Pen(System.Windows.Media.Brushes.White,1.5),end,end-b);
            }
            dc.Pop();dc.Pop();
            if(Mode=="compare"&&Original!=null)
            {
                dc.PushClip(new RectangleGeometry(new Rect(frame.X,frame.Y,frame.Width*split,frame.Height)));dc.DrawImage(Original,frame);dc.Pop();
                double x=frame.X+frame.Width*split;dc.DrawLine(new Pen(System.Windows.Media.Brushes.White,2),new(x,frame.Top),new(x,frame.Bottom));dc.DrawEllipse(System.Windows.Media.Brushes.White,new Pen(System.Windows.Media.Brushes.DarkSlateGray,1),new Point(x,frame.Y+frame.Height*.5),10,10);
            }
        }
        // Selection also remains visible over the source half of comparison.
        if(selectedGeometry!=null)
        {
            dc.PushTransform(new TranslateTransform(frame.X,frame.Y));dc.PushTransform(new ScaleTransform(frame.Width/1000,frame.Height/1000));
            double pixel=1000/frame.Width;
            dc.DrawGeometry(new SolidColorBrush(Color.FromArgb(45,255,213,45)),new Pen(new SolidColorBrush(Color.FromRgb(30,48,40)),4.5*pixel),selectedGeometry);
            dc.DrawGeometry(null,new Pen(new SolidColorBrush(Color.FromRgb(255,216,70)),2*pixel),selectedGeometry);dc.Pop();dc.Pop();
        }
        if(selection!=null)dc.DrawImage(selection,frame);dc.Pop();
    }
    protected override void OnMouseDown(MouseButtonEventArgs e)
    {
        if(Draft==null)return;Focus();last=e.GetPosition(this);var frame=Frame();
        if(e.ChangedButton==MouseButton.Middle){panning=true;CaptureMouse();return;}
        if(e.ChangedButton!=MouseButton.Left||!frame.Contains(last))return;
        if(Mode=="compare"&&Math.Abs(last.X-frame.X-frame.Width*split)<22){comparing=true;CaptureMouse();return;}
        int x=Math.Clamp((int)((last.X-frame.X)/frame.Width*Draft.Side),0,Draft.Side-1),y=Math.Clamp((int)((last.Y-frame.Y)/frame.Height*Draft.Side),0,Draft.Side-1);PixelPicked?.Invoke(this,new(y*Draft.Side+x));e.Handled=true;
    }
    protected override void OnMouseMove(MouseEventArgs e)
    {
        var p=e.GetPosition(this);if(panning){pan+=p-last;last=p;InvalidateVisual();}if(comparing){var f=Frame();split=Math.Clamp((p.X-f.X)/f.Width,.02,.98);InvalidateVisual();}
    }
    protected override void OnMouseUp(MouseButtonEventArgs e){panning=false;comparing=false;ReleaseMouseCapture();}
    protected override void OnMouseWheel(MouseWheelEventArgs e)
    {
        var old=Frame();var mouse=e.GetPosition(this);double rx=(mouse.X-old.X)/old.Width,ry=(mouse.Y-old.Y)/old.Height;zoom=Math.Clamp(zoom*Math.Exp(e.Delta/120.0*.12),.5,8);var current=Frame();pan+=new Vector(mouse.X-current.X-rx*current.Width,mouse.Y-current.Y-ry*current.Height);InvalidateVisual();e.Handled=true;
    }
}
