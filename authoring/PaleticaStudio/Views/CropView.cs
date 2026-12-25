using System.Windows;
using System.Windows.Input;
using System.Windows.Media;
using System.Windows.Media.Imaging;
using PaleticaStudio.Core;
namespace PaleticaStudio.Views;

public sealed class CropView : FrameworkElement
{
    public event EventHandler? CropChanged;
    public BitmapSource? Source { get; private set; }
    public CropBox Crop { get; private set; }=new(0,0,1);
    Point start,opposite;CropBox before=new(0,0,1);int drag;
    public CropView(){ClipToBounds=true;Focusable=true;Cursor=Cursors.Cross;}
    public void SetSource(BitmapSource? source,CropBox? crop=null)
    {
        Source=source;if(source!=null){int side=Math.Min(source.PixelWidth,source.PixelHeight);Crop=crop??new((source.PixelWidth-side)/2,(source.PixelHeight-side)/2,side);Imaging.ValidateCrop(Crop,source.PixelWidth,source.PixelHeight);}InvalidateVisual();
    }
    Rect ImageRect()
    {
        if(Source==null)return Rect.Empty;double scale=Math.Min(Math.Max(1,ActualWidth-20)/Source.PixelWidth,Math.Max(1,ActualHeight-20)/Source.PixelHeight);
        return new((ActualWidth-Source.PixelWidth*scale)/2,(ActualHeight-Source.PixelHeight*scale)/2,Source.PixelWidth*scale,Source.PixelHeight*scale);
    }
    Point ToPixel(Point p){var r=ImageRect();return new((p.X-r.X)*Source!.PixelWidth/r.Width,(p.Y-r.Y)*Source.PixelHeight/r.Height);}
    Rect CropRect(){var r=ImageRect();double s=r.Width/Source!.PixelWidth;return new(r.X+Crop.X*s,r.Y+Crop.Y*s,Crop.Side*s,Crop.Side*s);}
    protected override void OnRender(DrawingContext dc)
    {
        base.OnRender(dc);if(Source==null)return;var image=ImageRect();dc.DrawImage(Source,image);var box=CropRect();
        var shade=new GeometryGroup{FillRule=FillRule.EvenOdd};shade.Children.Add(new RectangleGeometry(image));shade.Children.Add(new RectangleGeometry(box));
        dc.DrawGeometry(new SolidColorBrush(Color.FromArgb(145,15,40,31)),null,shade);
        dc.DrawRectangle(null,new Pen(new SolidColorBrush(Color.FromRgb(206,241,212)),2),box);
        var gridPen=new Pen(new SolidColorBrush(Color.FromArgb(95,255,255,255)),1);
        for(int i=1;i<3;i++){double x=box.X+box.Width*i/3,y=box.Y+box.Height*i/3;dc.DrawLine(gridPen,new(x,box.Top),new(x,box.Bottom));dc.DrawLine(gridPen,new(box.Left,y),new(box.Right,y));}
        foreach(var p in new[]{box.TopLeft,box.TopRight,box.BottomRight,box.BottomLeft})dc.DrawRoundedRectangle(System.Windows.Media.Brushes.White,new Pen(new SolidColorBrush(Color.FromRgb(35,124,101)),1),new Rect(p.X-5,p.Y-5,10,10),2,2);
    }
    protected override void OnMouseDown(MouseButtonEventArgs e)
    {
        if(Source==null||e.ChangedButton!=MouseButton.Left)return;Focus();var p=e.GetPosition(this);var hit=ImageRect();hit.Inflate(10,10);if(!hit.Contains(p))return;var box=CropRect();before=Crop;start=ToPixel(p);drag=1;
        var corners=new[]{box.TopLeft,box.TopRight,box.BottomRight,box.BottomLeft};int corner=Array.FindIndex(corners,c=>(c-p).Length<16);
        if(corner>=0){drag=2;opposite=ToPixel(corners[(corner+2)%4]);}
        else if(!box.Contains(p)){if(!ImageRect().Contains(p))return;drag=3;opposite=start;}
        CaptureMouse();e.Handled=true;
    }
    protected override void OnMouseMove(MouseEventArgs e)
    {
        if(Source==null||drag==0||!IsMouseCaptured)return;var p=ToPixel(e.GetPosition(this));int x,y,side;
        if(drag==1){side=before.Side;x=(int)Math.Round(before.X+p.X-start.X);y=(int)Math.Round(before.Y+p.Y-start.Y);}
        else
        {
            double sx=Math.Sign(p.X-opposite.X),sy=Math.Sign(p.Y-opposite.Y);if(sx==0)sx=1;if(sy==0)sy=1;
            double maxX=sx>0?Source.PixelWidth-opposite.X:opposite.X,maxY=sy>0?Source.PixelHeight-opposite.Y:opposite.Y;
            side=(int)Math.Clamp(Math.Max(Math.Abs(p.X-opposite.X),Math.Abs(p.Y-opposite.Y)),Math.Min(16,Math.Max(1,Math.Min(maxX,maxY))),Math.Max(1,Math.Min(maxX,maxY)));
            x=(int)Math.Round(sx>0?opposite.X:opposite.X-side);y=(int)Math.Round(sy>0?opposite.Y:opposite.Y-side);
        }
        side=Math.Clamp(side,1,Math.Min(Source.PixelWidth,Source.PixelHeight));Crop=new(Math.Clamp(x,0,Source.PixelWidth-side),Math.Clamp(y,0,Source.PixelHeight-side),side);InvalidateVisual();CropChanged?.Invoke(this,EventArgs.Empty);
    }
    protected override void OnMouseUp(MouseButtonEventArgs e){if(drag!=0){drag=0;ReleaseMouseCapture();e.Handled=true;}}
    protected override void OnMouseWheel(MouseWheelEventArgs e)
    {
        if(Source==null)return;double cx=Crop.X+Crop.Side/2.0,cy=Crop.Y+Crop.Side/2.0;int max=Math.Min(Source.PixelWidth,Source.PixelHeight),side=Math.Clamp((int)Math.Round(Crop.Side*Math.Exp(-e.Delta/120.0*.09)),Math.Min(16,max),max);
        Crop=new(Math.Clamp((int)Math.Round(cx-side/2.0),0,Source.PixelWidth-side),Math.Clamp((int)Math.Round(cy-side/2.0),0,Source.PixelHeight-side),side);InvalidateVisual();CropChanged?.Invoke(this,EventArgs.Empty);e.Handled=true;
    }
}
