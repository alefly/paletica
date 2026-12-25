using System.Reflection;
namespace PaleticaStudio.Core;

// Fixed RGB-to-spectrum coefficients derived from Spectral.js 3.0.0 (MIT).
// Paint strengths, luminance weighting and integer portion limits are Paletica's.
public static class PaintMixer
{
    public const string Source = "Paletica KM v1 (Spectral.js 3.0.0)";
    sealed class Model
    {
        public double[][] Observer { get; set; } = [];
        public Pigment[] Pigments { get; set; } = [];
    }
    sealed class Pigment
    {
        public string Id { get; set; } = "";
        public double Strength { get; set; }
        public double Y { get; set; }
        public double[] Ks { get; set; } = [];
    }
    static readonly Lazy<Model> model = new(() =>
    {
        using var stream = Assembly.GetExecutingAssembly().GetManifestResourceStream("SpectralPigments.v1.json")!;
        return JsonSerializer.Deserialize<Model>(stream,new JsonSerializerOptions { PropertyNameCaseInsensitive=true })!;
    });
    static readonly Lazy<IReadOnlyList<Recipe>> candidates = new(BuildCandidates);
    public static IReadOnlyList<Recipe> Candidates => candidates.Value;
    static readonly double[][] xyzRgb =
    [
        [3.2409699419045226,-1.537383177570094,-0.4986107602930034],
        [-0.9692436362808796,1.8759675015077202,0.04155505740717559],
        [0.05563007969699366,-0.20397695888897652,1.0569715142428786]
    ];
    public static string MixHex(string[] pigments,int[] portions)
    {
        if(pigments.Length!=portions.Length||pigments.Length is <2 or >5||pigments.Distinct().Count()!=pigments.Length||portions.Any(p=>p<1)||portions.Sum()>30)
            throw new ArgumentException("Смесь: 2–5 разных красок, положительные порции, сумма до 30.");
        var indices=pigments.Select(id=>Array.FindIndex(model.Value.Pigments,p=>p.Id==id)).ToArray();
        if(indices.Any(i=>i<0))throw new ArgumentException("Неизвестная краска.");
        return Mix(indices,portions);
    }
    static string Mix(int[] indices,int[] portions)
    {
        var m=model.Value;Span<double> weights=stackalloc double[5];double total=0;
        for(int j=0;j<indices.Length;j++){var p=m.Pigments[indices[j]];weights[j]=portions[j]*p.Strength*p.Y;total+=weights[j];}
        Span<double> xyz=stackalloc double[3];xyz.Clear();
        for(int i=0;i<38;i++)
        {
            double ks=0;for(int j=0;j<indices.Length;j++)ks+=weights[j]*m.Pigments[indices[j]].Ks[i];ks/=total;
            double r=1+ks-Math.Sqrt(ks*ks+2*ks);
            for(int j=0;j<3;j++)xyz[j]+=m.Observer[j][i]*r;
        }
        Span<byte> rgb=stackalloc byte[3];
        for(int j=0;j<3;j++)
        {
            double linear=0;for(int k=0;k<3;k++)linear+=xyzRgb[j][k]*xyz[k];
            double srgb=linear>.0031308?1.055*Math.Pow(linear,1/2.4)-.055:12.92*linear;
            rgb[j]=(byte)Math.Clamp(Math.Floor(srgb*255+.5),0,255);
        }
        return $"#{rgb[0]:X2}{rgb[1]:X2}{rgb[2]:X2}";
    }
    static int Gcd(int a,int b){while(b!=0)(a,b)=(b,a%b);return a;}
    static Recipe Make(int[] indices,int[] portions)
    {
        int gcd=portions.Aggregate(Gcd);var normal=portions.Select(n=>n/gcd).ToArray();
        return new(Mix(indices,normal),indices.Select(i=>model.Value.Pigments[i].Id).ToArray(),normal,Source,0);
    }
    static IReadOnlyList<Recipe> BuildCandidates()
    {
        var result=new Dictionary<string,Recipe>();
        // Every two-paint ratio up to 30; coarse 3–5-paint seeds are refined for each source colour.
        for(int count=2;count<=5;count++)
        {
            int limit=count==2?30:count==3?9:count==4?6:5;
            var ids=new int[count];var parts=new int[count];
            void Portions(int slot,int remaining)
            {
                if(slot==count)
                {
                    if(parts.Aggregate(Gcd)!=1)return;
                    var r=Make(ids,parts);
                    if(!result.TryGetValue(r.Hex,out var old)||r.Pigments.Length<old.Pigments.Length||r.Pigments.Length==old.Pigments.Length&&r.Portions.Sum()<old.Portions.Sum())result[r.Hex]=r;
                    return;
                }
                for(int n=1;n<=remaining-(count-slot-1);n++){parts[slot]=n;Portions(slot+1,remaining-n);}
            }
            void Pigments(int slot,int start)
            {
                if(slot==count){Portions(0,limit);return;}
                for(int i=start;i<=12-(count-slot);i++){ids[slot]=i;Pigments(slot+1,i+1);}
            }
            Pigments(0,0);
        }
        // Dense white-rich seeds preserve pale, low-chroma highlights; dark coarse seeds alone
        // cannot cross a worse intermediate mixture to discover two compensating pigments.
        for(int a=1;a<12;a++)for(int b=a+1;b<12;b++)for(int x=1;x<=8;x++)for(int y=1;y<=8;y++)
        {
            var r=Make([0,a,b],[30-x-y,x,y]);if(!result.ContainsKey(r.Hex))result.Add(r.Hex,r);
        }
        return result.Values.ToArray();
    }
    // Neutral sources must not gain saturation just to achieve slightly closer lightness.
    public static double MatchCost(Lab source,Lab target)
    {
        double error=ColourScience.DeltaE(source,target),chroma=Math.Sqrt(source.A*source.A+source.B*source.B);
        double excess=chroma<12?Math.Max(0,Math.Sqrt(target.A*target.A+target.B*target.B)-Math.Max(6,chroma+3)):0;
        return error*error+.5*excess*excess;
    }
    public static List<Recipe> Refine(Lab target,IReadOnlyList<Recipe> seeds,CancellationToken token)
    {
        var result=new List<Recipe>();var cache=new Dictionary<string,(Recipe Recipe,double Cost)>();
        (Recipe Recipe,double Cost) Evaluate(int[] p)
        {
            string key=string.Join(',',p);if(cache.TryGetValue(key,out var value))return value;
            var indices=Enumerable.Range(0,12).Where(i=>p[i]>0).ToArray();var r=Make(indices,indices.Select(i=>p[i]).ToArray());
            value=(r,MatchCost(target,r.Lab));cache.Add(key,value);return value;
        }
        foreach(var seed in seeds)
        {
            token.ThrowIfCancellationRequested();var portions=new int[12];int scale=Math.Max(1,30/seed.Portions.Sum());
            for(int i=0;i<seed.Pigments.Length;i++)portions[Array.FindIndex(model.Value.Pigments,p=>p.Id==seed.Pigments[i])]=seed.Portions[i]*scale;
            var best=Evaluate(portions);
            for(int pass=0;pass<20;pass++)
            {
                token.ThrowIfCancellationRequested();int sum=portions.Sum(),count=portions.Count(p=>p>0);int[]? next=null;
                void Try(int from,int to)
                {
                    var candidate=(int[])portions.Clone();if(from>=0)candidate[from]--;if(to>=0)candidate[to]++;
                    int size=candidate.Count(p=>p>0);if(size is <2 or >5)return;
                    var value=Evaluate(candidate);if(value.Cost+.000001<best.Cost){best=value;next=candidate;}
                }
                for(int i=0;i<12;i++)
                {
                    if(sum<30&&(portions[i]>0||count<5))Try(-1,i);
                    if(portions[i]==0)continue;
                    if(portions[i]>1||count>2)Try(i,-1);
                    for(int j=0;j<12;j++)if(i!=j&&(portions[j]>0||count<5||portions[i]==1))Try(i,j);
                }
                if(next==null)break;portions=next;
            }
            result.Add(best.Recipe);
        }
        return result.DistinctBy(r=>r.Hex).ToList();
    }
}
